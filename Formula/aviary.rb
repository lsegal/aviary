# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.330'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.330/aviary_v1.0.330_darwin_arm64.tar.gz'
      sha256 '8f247bd2f321e9c8c806f4b53cfdd64534045fdadf8dd34d8670bc079d90e634'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.330/aviary_v1.0.330_darwin_amd64.tar.gz'
      sha256 '7f7f6553b735fca9d8d24dd0c68c050e500d202409e9e7a041cf66bc78fc3e06'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.330/aviary_v1.0.330_linux_arm64.tar.gz'
      sha256 '2a0fa11a33f8e0d1e81e01f01e7347320396ef91269c368624b1300c1118ac5e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.330/aviary_v1.0.330_linux_amd64.tar.gz'
      sha256 '5e1767af83d70a4457dce53a4183ab2a663e93a19ef3a3c7ed51b49a64d08e10'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
