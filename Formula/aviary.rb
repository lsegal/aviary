# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.346'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.346/aviary_v1.0.346_darwin_arm64.tar.gz'
      sha256 '3bbb822baa706f597b4b33e5a25721cb099824c614d2e8092bfc45a4aa53f229'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.346/aviary_v1.0.346_darwin_amd64.tar.gz'
      sha256 '7002eedfe359fb10435a25ef6c769bbc20ef9c0df36dba97db6b8e469abfb5a6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.346/aviary_v1.0.346_linux_arm64.tar.gz'
      sha256 '0ff2ce847b9feee52462f66dccdde94ae54e530fe89081adda1da07a42f6bf6e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.346/aviary_v1.0.346_linux_amd64.tar.gz'
      sha256 'aeb9849effcd13df6a20060092bf53f329e045938254d8cc825b0e53cb831b1f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
