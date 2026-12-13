# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.179'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.179/aviary_v1.0.179_darwin_arm64.tar.gz'
      sha256 '227635665ae6e5517ab49f6b7eab0183bd325fd204345ad58b611ac7634cec51'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.179/aviary_v1.0.179_darwin_amd64.tar.gz'
      sha256 'd72612803436437d5d4a180d70b1cda725b114c151e242aec71d9baf84900d5e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.179/aviary_v1.0.179_linux_arm64.tar.gz'
      sha256 'd28df8b533e29bb690799436edcc2e418ce0935bffb7222a96c00ba89ab22982'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.179/aviary_v1.0.179_linux_amd64.tar.gz'
      sha256 'e646a40f677b800c53d03f05182ef781bf46c79c4a4716050eca1fe0ab208ecf'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
