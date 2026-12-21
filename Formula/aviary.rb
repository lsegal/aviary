# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.274'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.274/aviary_v1.0.274_darwin_arm64.tar.gz'
      sha256 'db8ff98b3a13783d6cb310d012565e2de10db9096f4ee1b60d2453e55e7c6bb9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.274/aviary_v1.0.274_darwin_amd64.tar.gz'
      sha256 '9825c76b1e8f88cf897f95ae32bd61fa6d47701c68b60273728ebd232a93b146'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.274/aviary_v1.0.274_linux_arm64.tar.gz'
      sha256 'dce6edf261b9614f40805bcf7717ec8c4792512409260892f8f6edc4b76481fd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.274/aviary_v1.0.274_linux_amd64.tar.gz'
      sha256 '475f9220a2ee05feb7d9110ae2e8c3358ef1f1ca421a820a5b3f5d1b369f556f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
