# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.208'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.208/aviary_v1.0.208_darwin_arm64.tar.gz'
      sha256 '0baf01e19c468642cf653eeb0ae562caf354d5b92ad9941958fb184c2b3f0a82'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.208/aviary_v1.0.208_darwin_amd64.tar.gz'
      sha256 '9a87b5ad7180ecf052b43fa11cd1598d4e93a9f448aa7a2f629d9fc317065b9a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.208/aviary_v1.0.208_linux_arm64.tar.gz'
      sha256 '2c602a34219a443046dc3b4d9aec3e66b31b8db6c7a0cca11d0bac4de6bcadd6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.208/aviary_v1.0.208_linux_amd64.tar.gz'
      sha256 'be1e2554aea1f0657624b9c3453347980f2bb0bf9db8f9852234c055c9c7b0c1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
