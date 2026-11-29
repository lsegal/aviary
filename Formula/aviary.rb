# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.32'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.32/aviary_v1.0.32_darwin_arm64.tar.gz'
      sha256 'cd3ba3532ecc6fd8b56bc98163e31aa9147a8ccf27cd334cceffca10a4769666'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.32/aviary_v1.0.32_darwin_amd64.tar.gz'
      sha256 '8975cf4b49b5af319547b9e5c8891ebb0cbcc0bc8ccacbc3276b9e2c4b00c71f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.32/aviary_v1.0.32_linux_arm64.tar.gz'
      sha256 '25388fd5cab04a8a3971b9d31f7f81cb48e2cf7466a91ac3ca2b1a2ba345c546'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.32/aviary_v1.0.32_linux_amd64.tar.gz'
      sha256 'fdcb6ef10cab98cfcf41d24201ad8dc693a7e23ba51525008e541ce31d581caa'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
