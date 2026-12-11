# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.162'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.162/aviary_v1.0.162_darwin_arm64.tar.gz'
      sha256 'a97c5f2c81f7db62427df732a91bf9ed8dfcaa8701a7f4ec3b3c7edbe0736489'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.162/aviary_v1.0.162_darwin_amd64.tar.gz'
      sha256 '88014da30f40810c15bf9b0d626298d250857034ab3b84c86c9224f57316e0af'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.162/aviary_v1.0.162_linux_arm64.tar.gz'
      sha256 '4595702f569e60652b074a132c84e69ee3c4d8642e1ae84bdd8bf4d8422a6fd1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.162/aviary_v1.0.162_linux_amd64.tar.gz'
      sha256 'e317b3c79abbc3d777eb2bb9980e368ea9180dcbd6bfbfd29dfb560351e3659b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
