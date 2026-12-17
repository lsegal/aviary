# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.200'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.200/aviary_v1.0.200_darwin_arm64.tar.gz'
      sha256 'b6c94d286af422a615d531ff731eaac79c69470ab7c69e235111cbfbab9f6fc2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.200/aviary_v1.0.200_darwin_amd64.tar.gz'
      sha256 '2ff9d1e0cd2c55bd0765404aec7695aed2a2b146c04f4aec0de14a48a44162ee'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.200/aviary_v1.0.200_linux_arm64.tar.gz'
      sha256 'fe7906b5923b85e5ddf6e45f010d2abdf5313c4b656368966e7c1d7f2c609746'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.200/aviary_v1.0.200_linux_amd64.tar.gz'
      sha256 'dc42cdfe38cc0919da5f3c10a9635ae4cfaef7dfcfc445efcfd2316e44a1d7d3'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
