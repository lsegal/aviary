# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.362'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.362/aviary_v1.0.362_darwin_arm64.tar.gz'
      sha256 'fcaebabefe043091aed895368a980b4f413dd5262b481fa86481e2a9f35e93e3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.362/aviary_v1.0.362_darwin_amd64.tar.gz'
      sha256 'c084036faabf711291b875a3e50f78159b1a12b8aade6497ec2ac611e71cf2c8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.362/aviary_v1.0.362_linux_arm64.tar.gz'
      sha256 '5276f54fada1ccac04ab678c613e3cf2a024f09a420152aba6dd02254d6c3407'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.362/aviary_v1.0.362_linux_amd64.tar.gz'
      sha256 '2c039c94e85a2b9ac09bdd047a19eef2fab8bb70d0ec6427a69a4eac57598ac7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
