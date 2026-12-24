# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.288'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.288/aviary_v1.0.288_darwin_arm64.tar.gz'
      sha256 '3f4a2a399fb1e4521f1c7abd41df81643ee9487018bd80813cf335fca938c2fb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.288/aviary_v1.0.288_darwin_amd64.tar.gz'
      sha256 '0c99354cfbb7a5a2b20df7ce4f5c442da078a62c3edf56c4f6d989aa4c72ffd8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.288/aviary_v1.0.288_linux_arm64.tar.gz'
      sha256 '1bf797e01b74ea028b798e51c46d081ad543775264de3f39f6f48b632302d945'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.288/aviary_v1.0.288_linux_amd64.tar.gz'
      sha256 '1073aa367172ce487f2774778d4da69396c59e8f9406d199680b7d37c77f3d09'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
