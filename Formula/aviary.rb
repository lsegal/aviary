# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.324'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.324/aviary_v1.0.324_darwin_arm64.tar.gz'
      sha256 '0e530a95636bab50baec09dd731001d03e56f7ca462a1631917e04e813b98949'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.324/aviary_v1.0.324_darwin_amd64.tar.gz'
      sha256 '9cb6600aa3df37a34fe184df2d6f83a63dc6b143b2be9488831ed0c00db58028'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.324/aviary_v1.0.324_linux_arm64.tar.gz'
      sha256 '5e98df87bb61bbfdcc0346cdc2b0d4618c741e9c3cf0ee78e47efbde7b37f1f4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.324/aviary_v1.0.324_linux_amd64.tar.gz'
      sha256 '1fc54f7a6b3fcadb2c1eff565d5ed88eab522453daf0b54203d0fc8856d59a51'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
