# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.144'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.144/aviary_v1.0.144_darwin_arm64.tar.gz'
      sha256 'd3884a91e6d7c029bedf2e4ccd54b790525b5c75062d370b3b9a1737bf0117e4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.144/aviary_v1.0.144_darwin_amd64.tar.gz'
      sha256 '17b9c9b9b523dba27c59a239b4c0a2cad384aad4e9acb372fa956513cf16b183'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.144/aviary_v1.0.144_linux_arm64.tar.gz'
      sha256 '22c96eebf38cbcd32d0f335208fe569fbc2465c7b001f93a9f59b3b5d42d3d05'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.144/aviary_v1.0.144_linux_amd64.tar.gz'
      sha256 'd8c43f07f9643cd7fcf132eb1a2786781725d488df23176fed845022d10a40fe'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
