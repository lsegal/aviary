# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.120'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.120/aviary_v1.0.120_darwin_arm64.tar.gz'
      sha256 'b244b1a91fd20af6f4edda79cd46f209e9df70b282f5aa5bbf45ee5feef2100a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.120/aviary_v1.0.120_darwin_amd64.tar.gz'
      sha256 '148ee059ddb87bf68151290301ec045a90b6467b8327ca07bb66a0b19f966a98'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.120/aviary_v1.0.120_linux_arm64.tar.gz'
      sha256 'b3e7fd4033faa95e7c6d931a60b722dc5898fc69fccd4b8ff9f1f86bf2accfe1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.120/aviary_v1.0.120_linux_amd64.tar.gz'
      sha256 'b6b0b78e3fe0bbc388a0655530712e189dd6aca80fdbcdc5140745c4defa5ab2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
